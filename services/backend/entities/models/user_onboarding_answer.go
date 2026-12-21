package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// UserOnboardingAnswer represents a user's answer to an onboarding question
type UserOnboardingAnswer struct {
	ID              string      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID          string      `gorm:"column:userId;type:uuid;not null;index:idx_user_question,priority:1;uniqueIndex:user_question_unique,priority:1" json:"userId"`
	QuestionID      string      `gorm:"column:questionId;type:varchar(100);not null;index:idx_user_question,priority:2;uniqueIndex:user_question_unique,priority:2" json:"questionId"`
	AnswerText      *string     `gorm:"column:answerText;type:text" json:"answerText,omitempty"`
	AnswerTextArray StringArray `gorm:"column:answerTextArray;type:text[];default:'{}'" json:"answerTextArray,omitempty"`
	AnswerBoolean   *bool       `gorm:"column:answerBoolean" json:"answerBoolean,omitempty"`
	AnswerNumber    *int        `gorm:"column:answerNumber" json:"answerNumber,omitempty"`
	AnswerJson      interface{} `gorm:"column:answerJson;type:jsonb" json:"answerJson,omitempty"`
	CreatedAt       time.Time   `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time   `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
}

// TableName specifies the table name for UserOnboardingAnswer model
func (UserOnboardingAnswer) TableName() string {
	return "UserOnboardingAnswer"
}

// BeforeCreate generates UUIDv7 for the ID field
func (u *UserOnboardingAnswer) BeforeCreate(tx *gorm.DB) error {
	if u.ID == "" {
		u.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
