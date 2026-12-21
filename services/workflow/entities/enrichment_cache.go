package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// EnrichmentCache represents a cached provider API response
// Maps to Prisma model: EnrichmentCache
type EnrichmentCache struct {
	ID string `json:"id" gorm:"primaryKey;column:id;type:uuid"`

	// Cache key (composite unique constraint)
	Provider   string `json:"provider" gorm:"column:provider;type:text;not null"`
	ActionType string `json:"actionType" gorm:"column:actionType;type:text;not null"`
	InputHash  string `json:"inputHash" gorm:"column:inputHash;type:text;not null"`
	InputRaw   string `json:"inputRaw" gorm:"column:inputRaw;type:jsonb;default:'{}'"`

	// Result (NULL when not_found - we don't cache 404s)
	ResultRaw        *string `json:"resultRaw,omitempty" gorm:"column:resultRaw;type:jsonb"`
	ResultNormalized *string `json:"resultNormalized,omitempty" gorm:"column:resultNormalized;type:jsonb"`

	// Freshness management
	EnrichedAt time.Time `json:"enrichedAt" gorm:"column:enrichedAt;type:timestamptz;not null;default:now()"`
	TtlDays    int       `json:"ttlDays" gorm:"column:ttlDays;default:30"`
	ExpiresAt  time.Time `json:"expiresAt" gorm:"column:expiresAt;type:timestamptz;not null"`

	// Revalidation lock (prevents thundering herd on stale entries)
	IsRevalidating        *bool      `json:"isRevalidating,omitempty" gorm:"column:isRevalidating;default:false"`
	RevalidationStartedAt *time.Time `json:"revalidationStartedAt,omitempty" gorm:"column:revalidationStartedAt;type:timestamptz"`

	// Usage tracking
	HitCount       int       `json:"hitCount" gorm:"column:hitCount;default:0"`
	LastAccessedAt time.Time `json:"lastAccessedAt" gorm:"column:lastAccessedAt;type:timestamptz;not null;default:now()"`

	// Audit
	CreatedAt time.Time `json:"createdAt" gorm:"column:createdAt;type:timestamptz;not null;default:now()"`
	UpdatedAt time.Time `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;not null;default:now()"`
}

// TableName overrides the default table name
func (EnrichmentCache) TableName() string {
	return "public.\"EnrichmentCache\""
}

// IsExpired checks if the cache entry has expired
func (e *EnrichmentCache) IsExpired() bool {
	return time.Now().After(e.ExpiresAt)
}

// IsStale checks if the entry is currently being revalidated
func (e *EnrichmentCache) IsStale() bool {
	return e.IsRevalidating != nil && *e.IsRevalidating
}

// IncrementHitCount increments the hit count and updates last accessed time
func (e *EnrichmentCache) IncrementHitCount() {
	e.HitCount++
	e.LastAccessedAt = time.Now()
}

// BeforeCreate generates UUIDv7 for the ID field
func (e *EnrichmentCache) BeforeCreate(tx *gorm.DB) error {
	if e.ID == "" {
		e.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
