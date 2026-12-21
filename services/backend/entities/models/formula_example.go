package models

import (
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/pgvector/pgvector-go"
	"time"
)

// FormulaExample represents a natural language to formula mapping
type FormulaExample struct {
	ID          uuid.UUID       `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	Prompt      string          `gorm:"type:text;not null" json:"prompt"`
	Formula     string          `gorm:"type:text;not null" json:"formula"`
	Explanation string          `gorm:"type:text" json:"explanation"`
	Category    string          `gorm:"type:varchar(50)" json:"category"`
	Difficulty  string          `gorm:"type:varchar(20)" json:"difficulty"`
	Tags        pq.StringArray  `gorm:"type:text[]" json:"tags"`
	Embedding   pgvector.Vector `gorm:"type:vector(1536)" json:"-"`
	UsageCount  int             `gorm:"default:0" json:"usage_count"`
	CreatedAt   time.Time       `gorm:"default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt   time.Time       `gorm:"default:CURRENT_TIMESTAMP" json:"updated_at"`
}

// TableName specifies the table name for GORM
func (FormulaExample) TableName() string {
	return "FormulaExample"
}
