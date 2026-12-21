package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// User represents a user in the system
type User struct {
	ID                string       `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Email             string       `gorm:"column:email;uniqueIndex;not null" json:"email"`
	ClerkUserID       string       `gorm:"column:clerkUserId;uniqueIndex" json:"clerkUserId,omitempty"`
	FirstName         string       `gorm:"column:firstName;not null" json:"firstName"`
	LastName          string       `gorm:"column:lastName;not null" json:"lastName"`
	AvatarUrl         *string      `gorm:"column:avatarUrl" json:"avatarUrl,omitempty"`
	Password          *string      `gorm:"column:password" json:"-"`
	Settings          UserSettings `gorm:"column:settings;type:jsonb" json:"-"` // has server-owned keys, so clients never see it
	Status            string       `gorm:"column:status;type:varchar(50);default:'PENDING'" json:"status"`
	EmailVerifiedAt   *time.Time   `gorm:"column:emailVerifiedAt" json:"emailVerifiedAt,omitempty"`
	LastActivityAt    *time.Time   `gorm:"column:lastActivityAt" json:"lastActivityAt,omitempty"`
	LastLoginAt       *time.Time   `gorm:"column:lastLoginAt" json:"lastLoginAt,omitempty"`
	IsOnboarded       bool         `gorm:"column:isOnboarded;default:false" json:"isOnboarded"`
	OnboardingAnswers JSONB        `gorm:"column:onboardingAnswers;type:jsonb;default:'{}'" json:"onboardingAnswers,omitempty"`
	Role              string       `gorm:"column:role;type:varchar(50);default:'user'" json:"role"`
	CreatedAt         time.Time    `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt         time.Time    `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt         *time.Time   `gorm:"column:deletedAt" json:"deletedAt,omitempty"`

	// Relations
	Members            []WorkspaceMember   `gorm:"foreignKey:UserID" json:"members,omitempty"`
	WaterfallTemplates []WaterfallTemplate `gorm:"foreignKey:CreatedByUserID;references:ID" json:"waterfallTemplates,omitempty"`

	// Transient fields (not in Prisma schema, for backward compatibility)
	Name           string `gorm:"-" json:"name,omitempty"`
	OrganizationID string `gorm:"-" json:"organizationId,omitempty"`
}

// TableName specifies the table name for User model
func (User) TableName() string {
	return "User"
}

// UserSettings is User.Settings. Old rows can hold any JSON there. A value that is not an object
// reads as empty, so it never stops a user from loading.
type UserSettings map[string]interface{}

// Value implements the driver.Valuer interface.
func (s UserSettings) Value() (driver.Value, error) {
	return JSONB(s).Value()
}

// Scan implements the sql.Scanner interface.
func (s *UserSettings) Scan(value interface{}) error {
	var object JSONB
	var wrongType *json.UnmarshalTypeError
	if err := object.Scan(value); err != nil && !errors.As(err, &wrongType) {
		return err
	}
	if object == nil {
		object = JSONB{}
	}
	*s = UserSettings(object)
	return nil
}

// UserSettingEmailFree is the key in User.Settings for Emailable's answer: true for an
// address at a mailbox provider, whose domain says nothing about a company. Only the server writes
// it. UpdateUserEmail removes it, because the answer was about the old address.
const UserSettingEmailFree = "_emailFree"

// EmailFree returns the stored Emailable answer. known is false when there is none.
func (u *User) EmailFree() (free, known bool) {
	free, known = u.Settings[UserSettingEmailFree].(bool)
	return free, known
}

// SetEmailFree keeps the Emailable answer with the user.
func (u *User) SetEmailFree(free bool) {
	if u.Settings == nil {
		u.Settings = UserSettings{}
	}
	u.Settings[UserSettingEmailFree] = free
}

// PlatformAdminRole is the User.Role value that grants access to the /admin routes.
const PlatformAdminRole = "admin"

// IsPlatformAdmin reports whether the user may use the /admin routes. The admin
// middleware and the /users/me response both use it.
func (u *User) IsPlatformAdmin() bool {
	return u != nil && u.Role == PlatformAdminRole
}

// BeforeCreate generates UUIDv7 for the ID field
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == "" {
		u.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
