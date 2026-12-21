package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WorkspaceEntitlement represents a snapshot of entitlements for a specific workspace subscription
type WorkspaceEntitlement struct {
	ID          string     `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkspaceID string     `gorm:"column:workspaceId;type:uuid;not null;uniqueIndex" json:"workspaceId"`
	Workspace   *Workspace `gorm:"foreignKey:WorkspaceID;constraint:OnDelete:CASCADE" json:"workspace,omitempty"`

	// Quotas
	TotalLiveTables  int  `gorm:"column:totalLiveTables;not null" json:"totalLiveTables"`
	TotalDraftTables int  `gorm:"column:totalDraftTables;not null" json:"totalDraftTables"`
	RowsPerTable     int  `gorm:"column:rowsPerTable;not null" json:"rowsPerTable"`
	TotalMembers     *int `gorm:"column:totalMembers" json:"totalMembers,omitempty"` // null = unlimited

	// Integration Features
	IntegrationsStandard  bool   `gorm:"column:integrationsStandard;not null" json:"integrationsStandard"`
	IntegrationsPremium   bool   `gorm:"column:integrationsPremium;not null" json:"integrationsPremium"`
	CrmSyncDirection      string `gorm:"column:crmSyncDirection;not null" json:"crmSyncDirection"` // "one_way" | "two_way"
	CrmSyncSchedule       string `gorm:"column:crmSyncSchedule;not null" json:"crmSyncSchedule"`   // "daily" | "hourly"
	OutboundSyncDirection string `gorm:"column:outboundSyncDirection;not null" json:"outboundSyncDirection"`

	// API Features
	WebhooksEnabled        bool   `gorm:"column:webhooksEnabled;not null" json:"webhooksEnabled"`
	WebhookCreditCost      *int   `gorm:"column:webhookCreditCost" json:"webhookCreditCost,omitempty"`
	HTTPAPIEnabled         bool   `gorm:"column:httpApiEnabled;not null" json:"httpApiEnabled"`
	HTTPAPICreditCost      *int   `gorm:"column:httpApiCreditCost" json:"httpApiCreditCost,omitempty"`
	SchedulingInterval     string `gorm:"column:schedulingInterval;not null" json:"schedulingInterval"` // "1_hour" | "15_min"
	MinIntervalSeconds     int    `gorm:"column:minIntervalSeconds;not null;default:3600" json:"minIntervalSeconds"`
	MaxConcurrentSchedules *int   `gorm:"column:maxConcurrentSchedules" json:"maxConcurrentSchedules,omitempty"` // null = unlimited

	// AI & Enrichments
	AIModelsStandard    bool `gorm:"column:aiModelsStandard;not null" json:"aiModelsStandard"`
	AIModelsPremium     bool `gorm:"column:aiModelsPremium;not null" json:"aiModelsPremium"`
	EnrichmentsStandard bool `gorm:"column:enrichmentsStandard;not null" json:"enrichmentsStandard"`
	EnrichmentsPremium  bool `gorm:"column:enrichmentsPremium;not null" json:"enrichmentsPremium"`

	// Support
	SupportLevel     string `gorm:"column:supportLevel;not null" json:"supportLevel"`         // "chat" | "priority"
	MigrationSupport string `gorm:"column:migrationSupport;not null" json:"migrationSupport"` // "none" | "1_hour" | "complete"

	// Strategic Resource & Overload Guardrails (nil = unlimited)
	MaxWorkbooks                *int   `gorm:"column:maxWorkbooks" json:"maxWorkbooks,omitempty"`
	MaxTotalTables              *int   `gorm:"column:maxTotalTables" json:"maxTotalTables,omitempty"`
	MaxWorkspaceRows            *int   `gorm:"column:maxWorkspaceRows" json:"maxWorkspaceRows,omitempty"`
	MaxWorkspaceDbBytes         *int64 `gorm:"column:maxWorkspaceDbBytes" json:"maxWorkspaceDbBytes,omitempty"`
	MaxCellPayloadBytes         *int   `gorm:"column:maxCellPayloadBytes" json:"maxCellPayloadBytes,omitempty"`
	MaxColumnsPerTable          *int   `gorm:"column:maxColumnsPerTable" json:"maxColumnsPerTable,omitempty"`
	MaxProcessorColumnsPerTable *int   `gorm:"column:maxProcessorColumnsPerTable" json:"maxProcessorColumnsPerTable,omitempty"`
	MonthlyCellRunsLimit        *int   `gorm:"column:monthlyCellRunsLimit" json:"monthlyCellRunsLimit,omitempty"`
	ScheduledRunsPerMonth       *int   `gorm:"column:scheduledRunsPerMonth" json:"scheduledRunsPerMonth,omitempty"`
	MaxWebhooks                 *int   `gorm:"column:maxWebhooks" json:"maxWebhooks,omitempty"`
	WebhookEndpointRps          *int   `gorm:"column:webhookEndpointRps" json:"webhookEndpointRps,omitempty"`
	WebhookWorkspaceRps         *int   `gorm:"column:webhookWorkspaceRps" json:"webhookWorkspaceRps,omitempty"`
	WebhookMaxPayloadBytes      *int   `gorm:"column:webhookMaxPayloadBytes" json:"webhookMaxPayloadBytes,omitempty"`
	WebhookEventsPerMonth       *int   `gorm:"column:webhookEventsPerMonth" json:"webhookEventsPerMonth,omitempty"`
	WebhookRetentionDays        *int   `gorm:"column:webhookRetentionDays" json:"webhookRetentionDays,omitempty"`
	RawLogRetentionDays         *int   `gorm:"column:rawLogRetentionDays" json:"rawLogRetentionDays,omitempty"`
	MaxIntegrations             *int   `gorm:"column:maxIntegrations" json:"maxIntegrations,omitempty"`
	MaxConcurrentTableRuns      *int   `gorm:"column:maxConcurrentTableRuns" json:"maxConcurrentTableRuns,omitempty"`
	MaxConcurrentSse            *int   `gorm:"column:maxConcurrentSse" json:"maxConcurrentSse,omitempty"`
	MaxFileUploadBytes          *int   `gorm:"column:maxFileUploadBytes" json:"maxFileUploadBytes,omitempty"`
	MaxWorkspaceStorageBytes    *int64 `gorm:"column:maxWorkspaceStorageBytes" json:"maxWorkspaceStorageBytes,omitempty"`

	// Tracking
	SourcePlanID *string                `gorm:"column:sourcePlanId;type:uuid" json:"sourcePlanId,omitempty"`
	PlanKey      string                 `gorm:"column:planKey;not null;default:''" json:"planKey"`
	SnapshotAt   time.Time              `gorm:"column:snapshotAt;not null;default:now()" json:"snapshotAt"`
	Addons       map[string]interface{} `gorm:"column:addons;type:jsonb" json:"addons,omitempty"` // Future: track addon modifications

	CreatedAt time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
}

// TableName specifies the table name for WorkspaceEntitlement model
func (WorkspaceEntitlement) TableName() string {
	return "WorkspaceEntitlement"
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *WorkspaceEntitlement) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}

// EntitlementFeature represents different features that can be checked
type EntitlementFeature string

const (
	FeatureWebhooks             EntitlementFeature = "webhooks"
	FeatureHTTPAPI              EntitlementFeature = "http_api"
	FeatureIntegrationsStandard EntitlementFeature = "integrations_standard"
	FeatureIntegrationsPremium  EntitlementFeature = "integrations_premium"
	FeatureAIModelsStandard     EntitlementFeature = "ai_models_standard"
	FeatureAIModelsPremium      EntitlementFeature = "ai_models_premium"
	FeatureEnrichmentsStandard  EntitlementFeature = "enrichments_standard"
	FeatureEnrichmentsPremium   EntitlementFeature = "enrichments_premium"
	FeatureCRMTwoWaySync        EntitlementFeature = "crm_two_way_sync"
	FeatureCRMHourlySync        EntitlementFeature = "crm_hourly_sync"
	FeatureScheduling15Min      EntitlementFeature = "scheduling_15_min"
)

// HasFeature checks if the workspace entitlement has a specific feature enabled
func (w *WorkspaceEntitlement) HasFeature(feature EntitlementFeature) bool {
	switch feature {
	case FeatureWebhooks:
		return w.WebhooksEnabled
	case FeatureHTTPAPI:
		return w.HTTPAPIEnabled
	case FeatureIntegrationsStandard:
		return w.IntegrationsStandard
	case FeatureIntegrationsPremium:
		return w.IntegrationsPremium
	case FeatureAIModelsStandard:
		return w.AIModelsStandard
	case FeatureAIModelsPremium:
		return w.AIModelsPremium
	case FeatureEnrichmentsStandard:
		return w.EnrichmentsStandard
	case FeatureEnrichmentsPremium:
		return w.EnrichmentsPremium
	case FeatureCRMTwoWaySync:
		return w.CrmSyncDirection == "two_way"
	case FeatureCRMHourlySync:
		return w.CrmSyncSchedule == "hourly"
	case FeatureScheduling15Min:
		return w.SchedulingInterval == "15_min"
	default:
		return false
	}
}

// CanAddMembers checks if workspace can add more members
func (w *WorkspaceEntitlement) CanAddMembers(currentMemberCount int) bool {
	// null = unlimited
	if w.TotalMembers == nil {
		return true
	}
	return currentMemberCount < *w.TotalMembers
}

// CanAddTable checks if workspace can add more tables
func (w *WorkspaceEntitlement) CanAddTable(currentTableCount int) bool {
	return currentTableCount < w.TotalLiveTables
}

// CanAddRows checks if a table can add more rows
func (w *WorkspaceEntitlement) CanAddRows(currentRowCount int) bool {
	return currentRowCount < w.RowsPerTable
}

// EntitlementChecker is an interface that both WorkspaceEntitlement and PlanWorkspaceEntitlement implement
type EntitlementChecker interface {
	HasFeature(feature EntitlementFeature) bool
	GetTotalLiveTables() int
	GetRowsPerTable() int
	GetTotalMembers() *int
	GetWebhooksEnabled() bool
	GetHTTPAPIEnabled() bool
	GetSchedulingInterval() string
	GetMinIntervalSeconds() int
	GetMaxConcurrentSchedules() *int
	GetMaxWorkbooks() *int
	GetMaxTotalTables() *int
	GetMaxWorkspaceRows() *int
	GetScheduledRunsPerMonth() *int
	GetMaxWebhooks() *int
	GetMaxIntegrations() *int
	GetMaxConcurrentSse() *int
	GetMaxFileUploadBytes() *int
	GetPlanKey() string
}

// Implement EntitlementChecker for WorkspaceEntitlement
func (w *WorkspaceEntitlement) GetTotalLiveTables() int         { return w.TotalLiveTables }
func (w *WorkspaceEntitlement) GetRowsPerTable() int            { return w.RowsPerTable }
func (w *WorkspaceEntitlement) GetTotalMembers() *int           { return w.TotalMembers }
func (w *WorkspaceEntitlement) GetWebhooksEnabled() bool        { return w.WebhooksEnabled }
func (w *WorkspaceEntitlement) GetHTTPAPIEnabled() bool         { return w.HTTPAPIEnabled }
func (w *WorkspaceEntitlement) GetSchedulingInterval() string   { return w.SchedulingInterval }
func (w *WorkspaceEntitlement) GetMinIntervalSeconds() int      { return w.MinIntervalSeconds }
func (w *WorkspaceEntitlement) GetMaxConcurrentSchedules() *int { return w.MaxConcurrentSchedules }
func (w *WorkspaceEntitlement) GetMaxWorkbooks() *int           { return w.MaxWorkbooks }
func (w *WorkspaceEntitlement) GetMaxTotalTables() *int         { return w.MaxTotalTables }
func (w *WorkspaceEntitlement) GetMaxWorkspaceRows() *int       { return w.MaxWorkspaceRows }
func (w *WorkspaceEntitlement) GetScheduledRunsPerMonth() *int  { return w.ScheduledRunsPerMonth }
func (w *WorkspaceEntitlement) GetMaxWebhooks() *int            { return w.MaxWebhooks }
func (w *WorkspaceEntitlement) GetMaxIntegrations() *int        { return w.MaxIntegrations }
func (w *WorkspaceEntitlement) GetMaxConcurrentSse() *int       { return w.MaxConcurrentSse }
func (w *WorkspaceEntitlement) GetMaxFileUploadBytes() *int     { return w.MaxFileUploadBytes }
func (w *WorkspaceEntitlement) GetPlanKey() string              { return w.PlanKey }

// IsSelfHost returns true when the entitlement belongs to the unlimited self-hosted plan.
func (w *WorkspaceEntitlement) IsSelfHost() bool {
	return w != nil && w.PlanKey == "self_host_plan"
}
