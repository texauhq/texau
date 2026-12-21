package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PlanWorkspaceEntitlement represents the entitlements template for a plan
type PlanWorkspaceEntitlement struct {
	ID     string `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	PlanID string `gorm:"column:planId;type:uuid;not null;uniqueIndex" json:"planId"`

	// Quotas
	TotalLiveTables int  `gorm:"column:totalLiveTables;not null;default:3" json:"totalLiveTables"`
	RowsPerTable    int  `gorm:"column:rowsPerTable;not null;default:10000" json:"rowsPerTable"`
	TotalMembers    *int `gorm:"column:totalMembers" json:"totalMembers,omitempty"` // null = unlimited

	// Integration Features
	IntegrationsStandard  bool   `gorm:"column:integrationsStandard;not null;default:true" json:"integrationsStandard"`
	IntegrationsPremium   bool   `gorm:"column:integrationsPremium;not null;default:false" json:"integrationsPremium"`
	CrmSyncDirection      string `gorm:"column:crmSyncDirection;not null;default:one_way" json:"crmSyncDirection"`
	CrmSyncSchedule       string `gorm:"column:crmSyncSchedule;not null;default:daily" json:"crmSyncSchedule"`
	OutboundSyncDirection string `gorm:"column:outboundSyncDirection;not null;default:one_way" json:"outboundSyncDirection"`

	// API Features
	WebhooksEnabled        bool   `gorm:"column:webhooksEnabled;not null;default:false" json:"webhooksEnabled"`
	WebhookCreditCost      *int   `gorm:"column:webhookCreditCost" json:"webhookCreditCost,omitempty"`
	HTTPAPIEnabled         bool   `gorm:"column:httpApiEnabled;not null;default:false" json:"httpApiEnabled"`
	HTTPAPICreditCost      *int   `gorm:"column:httpApiCreditCost" json:"httpApiCreditCost,omitempty"`
	SchedulingInterval     string `gorm:"column:schedulingInterval;not null;default:1_hour" json:"schedulingInterval"`
	MinIntervalSeconds     int    `gorm:"column:minIntervalSeconds;not null;default:3600" json:"minIntervalSeconds"`
	MaxConcurrentSchedules *int   `gorm:"column:maxConcurrentSchedules" json:"maxConcurrentSchedules,omitempty"` // null = unlimited

	// AI & Enrichments
	AIModelsStandard    bool `gorm:"column:aiModelsStandard;not null;default:true" json:"aiModelsStandard"`
	AIModelsPremium     bool `gorm:"column:aiModelsPremium;not null;default:false" json:"aiModelsPremium"`
	EnrichmentsStandard bool `gorm:"column:enrichmentsStandard;not null;default:true" json:"enrichmentsStandard"`
	EnrichmentsPremium  bool `gorm:"column:enrichmentsPremium;not null;default:false" json:"enrichmentsPremium"`

	// Support
	SupportLevel     string `gorm:"column:supportLevel;not null;default:chat" json:"supportLevel"`
	MigrationSupport string `gorm:"column:migrationSupport;not null;default:none" json:"migrationSupport"`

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

	Extra map[string]interface{} `gorm:"column:extra;type:jsonb" json:"extra,omitempty"`

	CreatedAt time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
}

// TableName specifies the table name for PlanWorkspaceEntitlement model
func (PlanWorkspaceEntitlement) TableName() string {
	return "PlanWorkspaceEntitlement"
}

// BeforeCreate generates UUIDv7 for the ID field
func (p *PlanWorkspaceEntitlement) BeforeCreate(tx *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}

// HasFeature checks if the plan entitlement has a specific feature enabled
func (p *PlanWorkspaceEntitlement) HasFeature(feature EntitlementFeature) bool {
	switch feature {
	case FeatureWebhooks:
		return p.WebhooksEnabled
	case FeatureHTTPAPI:
		return p.HTTPAPIEnabled
	case FeatureIntegrationsStandard:
		return p.IntegrationsStandard
	case FeatureIntegrationsPremium:
		return p.IntegrationsPremium
	case FeatureAIModelsStandard:
		return p.AIModelsStandard
	case FeatureAIModelsPremium:
		return p.AIModelsPremium
	case FeatureEnrichmentsStandard:
		return p.EnrichmentsStandard
	case FeatureEnrichmentsPremium:
		return p.EnrichmentsPremium
	case FeatureCRMTwoWaySync:
		return p.CrmSyncDirection == "two_way"
	case FeatureCRMHourlySync:
		return p.CrmSyncSchedule == "hourly"
	case FeatureScheduling15Min:
		return p.SchedulingInterval == "15_min"
	default:
		return false
	}
}

// Implement EntitlementChecker interface for PlanWorkspaceEntitlement
func (p *PlanWorkspaceEntitlement) GetTotalLiveTables() int         { return p.TotalLiveTables }
func (p *PlanWorkspaceEntitlement) GetRowsPerTable() int            { return p.RowsPerTable }
func (p *PlanWorkspaceEntitlement) GetTotalMembers() *int           { return p.TotalMembers }
func (p *PlanWorkspaceEntitlement) GetWebhooksEnabled() bool        { return p.WebhooksEnabled }
func (p *PlanWorkspaceEntitlement) GetHTTPAPIEnabled() bool         { return p.HTTPAPIEnabled }
func (p *PlanWorkspaceEntitlement) GetSchedulingInterval() string   { return p.SchedulingInterval }
func (p *PlanWorkspaceEntitlement) GetMinIntervalSeconds() int      { return p.MinIntervalSeconds }
func (p *PlanWorkspaceEntitlement) GetMaxConcurrentSchedules() *int { return p.MaxConcurrentSchedules }
func (p *PlanWorkspaceEntitlement) GetMaxWorkbooks() *int           { return p.MaxWorkbooks }
func (p *PlanWorkspaceEntitlement) GetMaxTotalTables() *int         { return p.MaxTotalTables }
func (p *PlanWorkspaceEntitlement) GetMaxWorkspaceRows() *int       { return p.MaxWorkspaceRows }
func (p *PlanWorkspaceEntitlement) GetScheduledRunsPerMonth() *int  { return p.ScheduledRunsPerMonth }
func (p *PlanWorkspaceEntitlement) GetMaxWebhooks() *int            { return p.MaxWebhooks }
func (p *PlanWorkspaceEntitlement) GetMaxIntegrations() *int        { return p.MaxIntegrations }
func (p *PlanWorkspaceEntitlement) GetMaxConcurrentSse() *int       { return p.MaxConcurrentSse }
func (p *PlanWorkspaceEntitlement) GetMaxFileUploadBytes() *int     { return p.MaxFileUploadBytes }
func (p *PlanWorkspaceEntitlement) GetPlanKey() string              { return "" }
