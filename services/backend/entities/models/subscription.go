package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SubscriptionTerm represents the billing term for a subscription
type SubscriptionTerm string

const (
	SubscriptionTermMonthly SubscriptionTerm = "MONTHLY"
	SubscriptionTermYearly  SubscriptionTerm = "YEARLY"
)

// Plan represents a billing plan
type Plan struct {
	ID          string    `json:"id" gorm:"column:id;primaryKey;type:uuid"`
	Key         string    `json:"key" gorm:"column:key;not null;uniqueIndex"`
	Version     int       `json:"version" gorm:"column:version;not null"`
	IsCurrent   bool      `json:"isCurrent" gorm:"column:isCurrent;not null;default:false"`
	Title       string    `json:"title" gorm:"column:title;not null"`
	Description *string   `json:"description,omitempty" gorm:"column:description"`
	CreatedAt   time.Time `json:"createdAt" gorm:"column:createdAt;autoCreateTime"`
	UpdatedAt   time.Time `json:"updatedAt" gorm:"column:updatedAt;autoUpdateTime"`
}

// TableName specifies the table name for Plan model
func (Plan) TableName() string {
	return "Plan"
}

// BeforeCreate generates UUIDv7 for the ID field
func (p *Plan) BeforeCreate(tx *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}

// Subscription represents a subscription. PlanId is the plan that is paid for. PendingPlanId is a
// note of a scheduled or unpaid plan change and gives no features.
type Subscription struct {
	ID                 string           `json:"id" gorm:"column:id;primaryKey;type:uuid"`
	WorkspaceId        string           `json:"workspaceId" gorm:"column:workspaceId;type:uuid;not null;uniqueIndex"`
	PlanId             *string          `json:"planId,omitempty" gorm:"column:planId;type:uuid;index"`
	Status             string           `json:"status" gorm:"column:status;not null"`
	CurrentPeriodStart *time.Time       `json:"currentPeriodStart,omitempty" gorm:"column:currentPeriodStart"`
	CurrentPeriodEnd   *time.Time       `json:"currentPeriodEnd,omitempty" gorm:"column:currentPeriodEnd"`
	TrialEnd           *time.Time       `json:"trialEnd,omitempty" gorm:"column:trialEnd"`
	BillingCycleAnchor *time.Time       `json:"billingCycleAnchor,omitempty" gorm:"column:billingCycleAnchor"`
	PendingPlanId      *string          `json:"pendingPlanId,omitempty" gorm:"column:pendingPlanId;type:uuid;index"`
	Term               SubscriptionTerm `json:"term" gorm:"column:term;not null;type:varchar(20)"`
	IsPaused           bool             `json:"isPaused" gorm:"column:isPaused;not null;default:false"`
	PausedAt           *time.Time       `json:"pausedAt,omitempty" gorm:"column:pausedAt"`
	ResumesAt          *time.Time       `json:"resumesAt,omitempty" gorm:"column:resumesAt"`
	CreatedAt          time.Time        `json:"createdAt" gorm:"column:createdAt;autoCreateTime"`
	UpdatedAt          time.Time        `json:"updatedAt" gorm:"column:updatedAt;autoUpdateTime"`
}

// TableName specifies the table name for Subscription model
func (Subscription) TableName() string {
	return "Subscription"
}

// BeforeCreate generates UUIDv7 for the ID field
func (s *Subscription) BeforeCreate(tx *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
