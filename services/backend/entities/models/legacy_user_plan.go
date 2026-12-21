package models

import "time"

// LegacyUserPlan represents a user's legacy plan from v2
type LegacyUserPlan struct {
	ID        string    `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Email     string    `gorm:"column:email;type:text;not null;uniqueIndex" json:"email"`
	Plan      string    `gorm:"column:plan;type:text;not null" json:"plan"`
	Codes     *int      `gorm:"column:codes;type:integer" json:"codes,omitempty"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz;not null;default:now()" json:"createdAt"`
}

// TableName specifies the table name for LegacyUserPlan model
func (LegacyUserPlan) TableName() string {
	return "LegacyUserPlan"
}
