package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

// JSONB is a custom type for PostgreSQL JSONB columns
type JSONB map[string]interface{}

// TableInstanceStatus represents the status of a table instance
type TableInstanceStatus string

const (
	TableInstanceStatusDraft     TableInstanceStatus = "draft"
	TableInstanceStatusRunning   TableInstanceStatus = "running"
	TableInstanceStatusCompleted TableInstanceStatus = "completed"
	TableInstanceStatusError     TableInstanceStatus = "error"
)

// Value implements the driver.Valuer interface for JSONB
func (j JSONB) Value() (driver.Value, error) {
	if j == nil {
		return json.Marshal(map[string]interface{}{})
	}
	return json.Marshal(j)
}

// Scan implements the sql.Scanner interface for JSONB
func (j *JSONB) Scan(value interface{}) error {
	if value == nil {
		*j = make(map[string]interface{})
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(bytes, j)
}

// TableInstance represents a table instance in the system
type TableInstance struct {
	ID                 string              `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkspaceID        string              `gorm:"column:workspaceId;type:uuid;not null;index" json:"workspaceId"`
	Name               string              `gorm:"type:varchar(255);not null" json:"name"`
	Description        *string             `gorm:"type:text" json:"description,omitempty"`
	TemplateID         *string             `gorm:"column:templateId;type:uuid;index" json:"templateId,omitempty"`
	DefaultRowLimit    *int                `gorm:"column:defaultRowLimit;type:int" json:"defaultRowLimit,omitempty"`
	MaxRowLimit        *int                `gorm:"column:maxRowLimit;type:int" json:"maxRowLimit,omitempty"`
	Settings           JSONB               `gorm:"type:jsonb;not null;default:'{}'" json:"settings"`
	IsActive           bool                `gorm:"column:isActive;default:false" json:"isActive"`
	CreditCostEstimate int                 `gorm:"column:creditCostEstimate;type:int;not null;default:0" json:"creditCostEstimate"`
	GraphStructure     JSONB               `gorm:"column:graphStructure;type:jsonb;not null;default:'{}'" json:"graphStructure"`
	ColumnMapping      JSONB               `gorm:"column:columnMapping;type:jsonb;not null;default:'{}'" json:"columnMapping"`
	IsPreview          bool                `gorm:"column:isPreview;not null;default:false" json:"isPreview"`
	Status             TableInstanceStatus `gorm:"type:TableInstanceStatus;not null;default:'draft'" json:"status"`
	WorkbookID         *string             `gorm:"column:workbookId;type:uuid;index" json:"workbookId,omitempty"`
	WorkbookOrder      int                 `gorm:"column:workbookOrder;not null;default:0" json:"workbookOrder"`
	// Views holds up to maxViewsPerTable saved filter+sort configurations.
	Views           TableViewList  `gorm:"column:views;type:jsonb;not null;default:'[]'" json:"views"`
	CreatedByUserID *string        `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	UpdatedByUserID *string        `gorm:"column:updatedByUserId;type:uuid" json:"updatedByUserId,omitempty"`
	CreatedAt       time.Time      `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time      `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deletedAt;index" json:"deletedAt,omitempty"`

	// Relations
	Columns   []TableColumn `gorm:"foreignKey:TableInstanceID" json:"columns,omitempty"`
	Workbook  *Workbook     `gorm:"foreignKey:WorkbookID" json:"workbook,omitempty"`
	CreatedBy *User         `gorm:"foreignKey:CreatedByUserID;references:ID" json:"createdBy,omitempty"`
	UpdatedBy *User         `gorm:"foreignKey:UpdatedByUserID;references:ID" json:"updatedBy,omitempty"`

	// Computed transient flags (not stored in DB; populated by service layer)
	HasScheduler        bool     `gorm:"-" json:"-"`
	HasWebhook          bool     `gorm:"-" json:"-"`
	TotalCreditConsumed *float64 `gorm:"-" json:"-"`
}

// TableName specifies the table name for TableInstance model
func (TableInstance) TableName() string {
	return "TableInstance"
}

// BeforeCreate generates UUIDv7 for the ID field and sets defaults
func (t *TableInstance) BeforeCreate(tx *gorm.DB) error {
	if t.ID == "" {
		t.ID = uuid.Must(uuid.NewV7()).String()
	}
	if len(t.Settings) == 0 {
		t.Settings = JSONB{}
	}
	if len(t.GraphStructure) == 0 {
		t.GraphStructure = JSONB{}
	}
	if len(t.ColumnMapping) == 0 {
		t.ColumnMapping = JSONB{}
	}
	if t.Views == nil {
		t.Views = TableViewList{}
	}
	return nil
}

// TableColumn represents a column in a table
type TableColumn struct {
	ID                     string          `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TableInstanceID        string          `gorm:"column:tableInstanceId;type:uuid;not null;index" json:"tableInstanceId"`
	ColumnName             string          `gorm:"column:columnName;type:varchar(255);not null" json:"columnName"`
	DisplayName            string          `gorm:"column:displayName;type:varchar(255);not null" json:"displayName"`
	ColumnType             string          `gorm:"column:columnType;type:varchar(50);not null" json:"columnType"`
	DataType               string          `gorm:"column:dataType;type:varchar(50);not null;default:'text'" json:"dataType"`
	DataSemanticType       *string         `gorm:"column:dataSemanticType;type:varchar(50)" json:"dataSemanticType,omitempty"`
	SkipFormatting         bool            `gorm:"column:skipFormatting;default:false" json:"skipFormatting"`
	ColumnOrder            int             `gorm:"column:columnOrder;type:int;not null;default:0" json:"columnOrder"`
	IsVisible              bool            `gorm:"column:isVisible;default:true" json:"isVisible"`
	IsRequired             bool            `gorm:"column:isRequired;default:false" json:"isRequired"`
	IsHiddenByDefault      bool            `gorm:"column:isHiddenByDefault;default:false" json:"isHiddenByDefault"`
	ParentColumnID         *string         `gorm:"column:parentColumnId;type:uuid;index" json:"parentColumnId,omitempty"`
	WaterfallGroupID       *string         `gorm:"column:waterfallGroupId;type:uuid;index" json:"waterfallGroupId,omitempty"`
	WaterfallGroup         *WaterfallGroup `gorm:"foreignKey:WaterfallGroupID" json:"waterfallGroup,omitempty"`
	ActionID               *string         `gorm:"column:actionId;type:uuid;index" json:"actionId,omitempty"`
	ActionUsageIncremented bool            `gorm:"column:actionUsageIncremented;default:false" json:"actionUsageIncremented"`
	WebhookConfigID        *string         `gorm:"column:webhookConfigId;type:uuid" json:"webhookConfigId,omitempty"`
	AutoUpdate             bool            `gorm:"column:autoUpdate;default:false" json:"autoUpdate"`
	ProcessorConfig        interface{}     `gorm:"column:processorConfig;type:jsonb" json:"processorConfig,omitempty"`
	DerivedConfig          interface{}     `gorm:"column:derivedConfig;type:jsonb" json:"derivedConfig,omitempty"`
	DatasourceConfig       interface{}     `gorm:"column:datasourceConfig;type:jsonb" json:"datasourceConfig,omitempty"`
	OutConfig              interface{}     `gorm:"column:outConfig;type:jsonb" json:"outConfig,omitempty"`
	// ConfigKeyConflicts names the configs that, as stored, have two keys for one field (set
	// by AfterFind; not stored, not serialized).
	ConfigKeyConflicts []string       `gorm:"-" json:"-"`
	AccountID          *string        `gorm:"column:accountId;type:uuid" json:"accountId,omitempty"`
	ValidationRules    interface{}    `gorm:"column:validationRules;type:jsonb" json:"validationRules,omitempty"`
	CreatedAt          time.Time      `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt          time.Time      `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt          gorm.DeletedAt `gorm:"column:deletedAt;index" json:"deletedAt,omitempty"`
	DeletedMetadata    JSONBRaw       `gorm:"column:deletedMetadata;type:jsonb" json:"deletedMetadata,omitempty"`

	// Transient fields for response enrichment (not stored in DB)
	Credits           *int     `gorm:"-" json:"credits,omitempty"`
	IconURL           *string  `gorm:"-" json:"iconUrl,omitempty"`
	IsCrm             *bool    `gorm:"-" json:"isCrm,omitempty"`
	IsOutgoing        *bool    `gorm:"-" json:"isOutgoing,omitempty"` // action sends row data out of TexAu (CRM push, Slack, export)
	ActionInputSchema JSONBRaw `gorm:"-" json:"-"`
}

// TableName specifies the table name for TableColumn model
func (TableColumn) TableName() string {
	return "TableColumn"
}

// BeforeCreate generates UUIDv7 for the ID field
func (t *TableColumn) BeforeCreate(tx *gorm.DB) error {
	if t.ID == "" {
		t.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}

// AfterFind puts the column configs in canonical key spelling as they are loaded. Rows
// written before configs were canonicalized on write can hold variant spellings (for
// example Http_Endpoint) that the workflow service reads as the canonical field; every
// backend reader then sees the same field the engine does. Nothing is written back.
//
// A config in which two keys set one field is left exactly as stored and its name is listed
// in ConfigKeyConflicts: readers take the strictest reading, the workflow fails the column's
// cells, and an update must send that config again in full.
func (t *TableColumn) AfterFind(*gorm.DB) error {
	t.ConfigKeyConflicts = nil
	for _, c := range []struct {
		name string
		v    *interface{}
	}{
		{"processorConfig", &t.ProcessorConfig},
		{"derivedConfig", &t.DerivedConfig},
		{"datasourceConfig", &t.DatasourceConfig},
		{"outConfig", &t.OutConfig},
	} {
		out := columncfg.CanonicalizeStoredValue(*c.v)
		if columncfg.StoredConflict(out) != nil {
			t.ConfigKeyConflicts = append(t.ConfigKeyConflicts, c.name)
		}
		*c.v = out
	}
	return nil
}

// TableRow represents a row in a table
type TableRow struct {
	ID              string         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TableInstanceID string         `gorm:"column:tableInstanceId;type:uuid;not null;index" json:"tableInstanceId"`
	Version         int            `gorm:"column:version;type:int;not null;default:1" json:"version"`
	ExecutionCount  int            `gorm:"column:executionCount;type:int;not null;default:0" json:"executionCount"`
	LastExecutionAt *time.Time     `gorm:"column:lastExecutionAt;type:timestamptz" json:"lastExecutionAt,omitempty"`
	CreatedByUserID *string        `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	UpdatedByUserID *string        `gorm:"column:updatedByUserId;type:uuid" json:"updatedByUserId,omitempty"`
	CreatedAt       time.Time      `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time      `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deletedAt;index" json:"deletedAt,omitempty"`

	// Relations
	CellDatas []CellData `gorm:"foreignKey:RowID" json:"cellDatas,omitempty"`
}

// TableName specifies the table name for TableRow model
func (TableRow) TableName() string {
	return "TableRow"
}

// BeforeCreate generates UUIDv7 for the ID field
func (t *TableRow) BeforeCreate(tx *gorm.DB) error {
	if t.ID == "" {
		t.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}

// CellData represents cell-level data storage for table execution
type CellData struct {
	ID               string      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	RowID            string      `gorm:"column:rowId;type:uuid;not null;index:idx_cell_row_col,priority:1;uniqueIndex:row_col_unique,priority:1" json:"rowId"`
	ColumnID         string      `gorm:"column:columnId;type:uuid;not null;index:idx_cell_row_col,priority:2;uniqueIndex:row_col_unique,priority:2" json:"columnId"`
	ValueText        *string     `gorm:"column:valueText;type:text" json:"valueText,omitempty"`
	ValueNumber      interface{} `gorm:"column:valueNumber;type:decimal" json:"valueNumber,omitempty"`
	ValueBoolean     *bool       `gorm:"column:valueBoolean" json:"valueBoolean,omitempty"`
	ValueDate        *time.Time  `gorm:"column:valueDate;type:timestamptz" json:"valueDate,omitempty"`
	ValueJson        interface{} `gorm:"column:valueJson;type:jsonb" json:"valueJson,omitempty"`
	RowResponse      interface{} `gorm:"column:rowResponse;type:jsonb" json:"rowResponse,omitempty"`
	ProcessingStatus string      `gorm:"column:processingStatus;type:varchar(50);not null;default:'idle';index" json:"processingStatus"`
	JobID            *string     `gorm:"column:jobId;type:uuid" json:"jobId,omitempty"`
	// WaitingOnColumnID is set on queued cells; read-only here, written by MarkCellsQueued
	WaitingOnColumnID *string `gorm:"column:waitingOnColumnId;type:uuid;->" json:"waitingOnColumnId,omitempty"`
	// QueuedFromStatus is the status before the cell was queued; read-only here, written by MarkCellsQueued
	QueuedFromStatus              *string     `gorm:"column:queuedFromStatus;->" json:"-"`
	ErrorMessage                  *string     `gorm:"column:errorMessage;type:text" json:"errorMessage,omitempty"`
	UserErrorMessage              *string     `gorm:"column:userErrorMessage;type:text" json:"userErrorMessage,omitempty"`
	ValidationError               *string     `gorm:"column:validationError;type:text" json:"validationError,omitempty"`
	WaterfallAttempts             int         `gorm:"column:waterfallAttempts;default:0" json:"waterfallAttempts"`
	WaterfallSuccessfulProviderID *string     `gorm:"column:waterfallSuccessfulProviderId;type:uuid" json:"waterfallSuccessfulProviderId,omitempty"`
	WaterfallExecutionLog         interface{} `gorm:"column:waterfallExecutionLog;type:jsonb;default:'[]'" json:"waterfallExecutionLog"`
	CreatedAt                     time.Time   `gorm:"column:createdAt;type:timestamptz;autoCreateTime" json:"createdAt"`
	UpdatedAt                     time.Time   `gorm:"column:updatedAt;type:timestamptz;autoUpdateTime" json:"updatedAt"`
	// RowVersion is the "TableRow"."version" produced by the write that last changed this cell.
	// Read-only for GORM: only the versioned upsert statements set it, so a GORM Save of a
	// loaded cell can never move it backwards.
	RowVersion                   int     `gorm:"column:rowVersion;->" json:"rowVersion"`
	InputHash                    *string `gorm:"column:inputHash;type:text" json:"inputHash,omitempty"`
	IsManualOverride             bool    `gorm:"column:isManualOverride;not null;default:false" json:"isManualOverride"`
	IsStale                      bool    `gorm:"column:isStale;not null;default:false" json:"isStale"`
	ForceOverwriteManualOverride bool    `gorm:"-" json:"-"`
}

// TableName specifies the table name for CellData model
func (CellData) TableName() string {
	return "CellData"
}

// BeforeCreate generates UUIDv7 for the ID field
func (c *CellData) BeforeCreate(tx *gorm.DB) error {
	if c.ID == "" {
		c.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}

// ColumnCellStats counts the cells of one column that hold a value and that failed.
type ColumnCellStats struct {
	Filled int
	Failed int
}

// WriteToTableConfig configures an out-type column operating in "write_to_table" mode.
type WriteToTableConfig struct {
	TargetTableID    string            `json:"targetTableId"`
	DedupKeyColumnID string            `json:"dedupKeyColumnId,omitempty"`
	ColumnMappings   map[string]string `json:"columnMappings"`
	HopDepth         int               `json:"hopDepth,omitempty"`
}
